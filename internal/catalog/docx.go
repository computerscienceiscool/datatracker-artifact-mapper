package catalog

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"errors"
	"io"
	"path/filepath"
	"strings"
)

const maxDocumentXML = 16 << 20

type paragraph struct {
	Text, Style string
	Index       int
}

func wordName(name xml.Name) bool {
	return name.Space == "http://schemas.openxmlformats.org/wordprocessingml/2006/main" ||
		name.Space == "http://purl.oclc.org/ooxml/wordprocessingml/main"
}

func readParagraphs(raw []byte) ([]paragraph, bool, error) {
	archive, err := zip.NewReader(bytes.NewReader(raw), int64(len(raw)))
	if err != nil {
		return nil, false, errors.New("invalid_docx_zip")
	}
	var document *zip.File
	for _, file := range archive.File {
		if file.Name == "word/document.xml" {
			if document != nil {
				return nil, false, errors.New("duplicate_document_xml")
			}
			document = file
		}
	}
	if document == nil {
		return nil, false, errors.New("missing_document_xml")
	}
	if document.UncompressedSize64 > maxDocumentXML {
		return nil, false, errors.New("document_xml_too_large")
	}
	reader, err := document.Open()
	if err != nil {
		return nil, false, errors.New("unreadable_document_xml")
	}
	data, readErr := io.ReadAll(io.LimitReader(reader, maxDocumentXML+1))
	closeErr := reader.Close()
	if readErr != nil || closeErr != nil || len(data) > maxDocumentXML {
		return nil, false, errors.New("unreadable_or_oversized_document_xml")
	}
	decoder := xml.NewDecoder(bytes.NewReader(data))
	paragraphs := []paragraph{}
	var current *paragraph
	var text strings.Builder
	tracked, insideText, seenBody := false, false, false
	insideBody, rootSeen, depth := false, false, 0
	for {
		token, err := decoder.Token()
		if err == io.EOF {
			if !seenBody {
				return nil, false, errors.New("missing_word_body")
			}
			return paragraphs, tracked, nil
		}
		if err != nil {
			return nil, false, errors.New("invalid_document_xml")
		}
		switch value := token.(type) {
		case xml.StartElement:
			depth++
			if depth == 1 {
				if rootSeen || !wordName(value.Name) || value.Name.Local != "document" {
					return nil, false, errors.New("invalid_word_document_root")
				}
				rootSeen = true
			}
			if !wordName(value.Name) {
				continue
			}
			switch value.Name.Local {
			case "body":
				if depth != 2 || seenBody {
					return nil, false, errors.New("invalid_word_body")
				}
				seenBody, insideBody = true, true
			case "ins", "del":
				tracked = true
			case "p":
				if !insideBody {
					continue
				}
				if current != nil {
					return nil, false, errors.New("nested_paragraphs_unsupported")
				}
				current = &paragraph{Index: len(paragraphs) + 1}
				text.Reset()
			case "pStyle":
				if current != nil {
					for _, attr := range value.Attr {
						if attr.Name.Local == "val" && wordName(attr.Name) {
							current.Style = attr.Value
						}
					}
				}
			case "t":
				insideText = current != nil
			case "tab", "br", "cr":
				if current != nil {
					separator := byte('\n')
					if value.Name.Local == "tab" {
						separator = '\t'
					}
					if err := text.WriteByte(separator); err != nil {
						return nil, false, errors.New("cannot_read_paragraph")
					}
				}
			}
		case xml.CharData:
			if depth == 0 && strings.TrimSpace(string(value)) != "" {
				return nil, false, errors.New("invalid_document_xml")
			}
			if insideText {
				if _, err := text.Write(value); err != nil {
					return nil, false, errors.New("cannot_read_paragraph")
				}
			}
		case xml.EndElement:
			depth--
			if !wordName(value.Name) {
				continue
			}
			if value.Name.Local == "body" {
				insideBody = false
			}
			if value.Name.Local == "t" {
				insideText = false
			}
			if value.Name.Local == "p" && current != nil {
				current.Text = strings.TrimSpace(text.String())
				paragraphs = append(paragraphs, *current)
				current = nil
			}
		}
	}
}

func extract(record *Record, paragraphs []paragraph) {
	for _, p := range paragraphs {
		label, value, labeled := strings.Cut(p.Text, ":")
		label = strings.ToLower(strings.TrimSpace(label))
		value = strings.TrimSpace(value)
		item := Evidence{Value: value, Label: label, Paragraph: p.Index}
		if labeled && value != "" {
			switch label {
			case "name":
				record.NameEvidence = append(record.NameEvidence, item)
			case "title":
				record.TitleEvidence = append(record.TitleEvidence, item)
			case "date", "dates", "time", "when", "meeting date", "start time", "end time":
				record.DateTimeEvidence = append(record.DateTimeEvidence, item)
			case "participants", "attendees", "present", "chair", "chairs", "scribe", "recorder", "facilitator":
				record.ParticipantEvidence = append(record.ParticipantEvidence, item)
			default:
				labeled = false
			}
		} else {
			labeled = false
		}
		if !labeled && p.Style == "Title" && p.Text != "" {
			record.TitleEvidence = append(record.TitleEvidence, Evidence{p.Text, "paragraph-style:Title", p.Index})
		}
	}
	names := distinct(record.NameEvidence)
	switch len(names) {
	case 0:
		name := strings.TrimSuffix(record.Filename, filepath.Ext(record.Filename))
		if validName(name) {
			record.SourceName, record.SourceNameOrigin = name, "filename-stem"
			record.Warnings = append(record.Warnings, "source_name_from_filename")
		} else {
			record.Warnings = append(record.Warnings, "invalid_filename_source_name")
		}
	case 1:
		if validName(names[0]) {
			record.SourceName, record.SourceNameOrigin = names[0], "embedded-name"
			if record.Filename != names[0]+filepath.Ext(record.Filename) {
				record.Warnings = append(record.Warnings, "embedded_name_differs_from_filename")
			}
		} else {
			record.Warnings = append(record.Warnings, "invalid_embedded_source_name")
		}
	default:
		record.Warnings = append(record.Warnings, "ambiguous_embedded_source_name")
	}
}
