package skills

import "testing"

func TestLibraryEntriesAreCompleteAndToolkitsResolve(t *testing.T) {
	loadLibrary()
	if len(libSkills) < 15 {
		t.Fatalf("library has %d skills", len(libSkills))
	}
	for _, s := range libSkills {
		if s.Name == "" || s.Description == "" || s.Category == "" || s.Body == "" {
			t.Errorf("%s: missing front matter or body", s.Key)
		}
		c := Content{Purpose: s.Description, BodyMD: s.Body}
		if err := c.Normalize(); err != nil {
			t.Errorf("%s: %v", s.Key, err)
		}
	}
	for _, k := range libToolkits {
		for _, key := range k.Skills {
			if _, ok := librarySkill(key); !ok {
				t.Errorf("toolkit %s lists unknown skill %s", k.Key, key)
			}
		}
	}
}

func TestParseSkillMD(t *testing.T) {
	f, body := ParseSkillMD("---\nname: X\ndescription: \"Does y\"\n---\n\n# How\nstep")
	if f["name"] != "X" || f["description"] != "Does y" || body != "# How\nstep" {
		t.Fatalf("got %v %q", f, body)
	}
	f, body = ParseSkillMD("no front matter")
	if len(f) != 0 || body != "no front matter" {
		t.Fatal("plain markdown should be all body")
	}
}
