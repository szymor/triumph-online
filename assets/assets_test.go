package assets

import (
	"encoding/json"
	"fmt"
	"image/png"
	"io/fs"
	"strings"
	"testing"
)

type object struct {
	Name       string
	Animations map[string]map[string]struct {
		Images []int
	}
}

type level struct {
	Name      string
	Size      [2]int
	Music     *string
	Backdrops []struct {
		Image  *int
		Colour []int
		Solid  string
	}
	Objects []struct{ Object string }
}

func read(t *testing.T, name string, v any) {
	t.Helper()
	data, err := FS.ReadFile(name)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(data, v); err != nil {
		t.Fatalf("%s: %v", name, err)
	}
}

func TestImagesFitTheirPage(t *testing.T) {
	var images map[string][9]int
	read(t, "images.json", &images)
	sizes := map[int][2]int{}
	for id, i := range images {
		page := i[0]
		if _, ok := sizes[page]; !ok {
			f, err := FS.Open(fmt.Sprintf("sprites-%d.png", page))
			if err != nil {
				t.Fatal(err)
			}
			c, err := png.DecodeConfig(f)
			f.Close()
			if err != nil {
				t.Fatal(err)
			}
			sizes[page] = [2]int{c.Width, c.Height}
		}
		if i[1]+i[3] > sizes[page][0] || i[2]+i[4] > sizes[page][1] {
			t.Errorf("image %s lies outside page %d", id, page)
		}
	}
}

func TestReferencesExist(t *testing.T) {
	var images map[string][9]int
	var objects map[string]object
	read(t, "images.json", &images)
	read(t, "objects.json", &objects)
	exists := func(id int) bool {
		_, ok := images[fmt.Sprint(id)]
		return ok
	}

	for key, o := range objects {
		for name, directions := range o.Animations {
			for direction, a := range directions {
				if len(a.Images) == 0 {
					t.Errorf("%s: animation %s, direction %s is empty", key, name, direction)
				}
				for _, id := range a.Images {
					if !exists(id) {
						t.Errorf("%s: no image %d", key, id)
					}
				}
			}
		}
	}

	files, err := fs.Glob(FS, "*/*.json")
	if err != nil {
		t.Fatal(err)
	}
	levels := 0
	music := map[string]bool{"blz-s1": true, "wrvu23": true} // played when a mission is won or lost
	for _, file := range files {
		var l level
		read(t, file, &l)
		if strings.HasPrefix(file, "levels/") {
			levels++
			if l.Music == nil {
				t.Errorf("%s has no music", file)
			}
		}
		if l.Music != nil {
			music[*l.Music] = true
		}
		for _, b := range l.Backdrops {
			if (b.Image == nil) == (b.Colour == nil) {
				t.Errorf("%s: a backdrop needs either an image or a colour", file)
			}
			if b.Image != nil && !exists(*b.Image) {
				t.Errorf("%s: no image %d", file, *b.Image)
			}
			if b.Solid != "" && b.Solid != "box" && b.Solid != "shape" {
				t.Errorf("%s: unknown solid %q", file, b.Solid)
			}
		}
		for _, o := range l.Objects {
			if _, ok := objects[o.Object]; !ok {
				t.Errorf("%s: no object %q", file, o.Object)
			}
		}
	}
	if levels != 9 {
		t.Errorf("found %d levels, want 9", levels)
	}
	for name := range music {
		data, err := Music.ReadFile("music/" + name + ".ogg")
		if err != nil {
			t.Error(err)
		} else if !strings.HasPrefix(string(data), "OggS") {
			t.Errorf("%s is not an OGG file", name)
		}
	}
}
