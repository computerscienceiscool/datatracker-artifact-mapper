package minutes

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestInputLimitsAndNonregularFiles(t *testing.T) {
	for _, name := range []string{"catalog-size", "mapping-size", "catalog-row", "mapping-row", "mapping-directory", "invalid-utf8"} {
		t.Run(name, func(t *testing.T) {
			options, parent, _, _ := fixture(t)
			switch name {
			case "catalog-size", "mapping-size":
				path, maximum := options.Catalog, int64(16<<20)
				if name == "mapping-size" {
					path, maximum = options.Mapping, 4<<20
				}
				file, err := os.OpenFile(path, os.O_WRONLY, 0600)
				if err != nil {
					t.Fatal(err)
				}
				resizeErr, closeErr := file.Truncate(maximum+1), file.Close()
				if resizeErr != nil || closeErr != nil {
					t.Fatalf("sparse fixture: %v %v", resizeErr, closeErr)
				}
			case "catalog-row":
				write(t, options.Catalog, []byte(strings.Repeat(" ", (1<<20)+1)+"{}\n"))
			case "mapping-row":
				write(t, options.Mapping, []byte(strings.Repeat(" ", (64<<10)+1)+"{}\n"))
			case "mapping-directory":
				options.Mapping = parent
			case "invalid-utf8":
				write(t, options.Mapping, []byte{0xff})
			}
			if _, err := Build(options); err == nil {
				t.Fatal("invalid or oversized input accepted")
			}
		})
	}
	options, parent, _, _ := fixture(t)
	bundle, err := Build(options)
	if err != nil {
		t.Fatal(err)
	}
	alias := filepath.Join(parent, "archive-alias")
	if err := os.Symlink(options.Root, alias); err != nil {
		t.Fatal(err)
	}
	if _, _, _, err := WriteFiles(bundle, filepath.Join(alias, "forbidden")); err == nil {
		t.Fatal("output through a source-root alias accepted")
	}
}

func TestWholeInputHashesChangeWithoutChangingTarget(t *testing.T) {
	options, _, _, _ := fixture(t)
	before, err := Build(options)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(options.Mapping)
	if err != nil {
		t.Fatal(err)
	}
	write(t, options.Mapping, append([]byte("\n"), raw...))
	after, err := Build(options)
	if err != nil || before.Plan.Target != after.Plan.Target || before.Plan.Mapping.SHA256 == after.Plan.Mapping.SHA256 {
		t.Fatal("whole mapping bytes were not bound")
	}
}
