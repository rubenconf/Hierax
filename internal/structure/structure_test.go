package structure

import (
	"fmt"
	"strings"
	"testing"
)

func brief(s *Structure) string {
	var layers, links []string
	for _, l := range s.Layers {
		layers = append(layers, fmt.Sprint(l.ID, " ", len(l.Files)))
	}
	for _, l := range s.Links {
		links = append(links, l.From+">"+l.To+map[bool]string{true: "!"}[l.Against])
	}
	return strings.Join([]string{strings.SplitN(s.Style, " ", 2)[0], strings.Join(layers, ","), strings.Join(links, ","), strings.Join(s.Features, ",")}, "|")
}

func TestRead(t *testing.T) {
	java := func(folder, class string, uses ...string) File {
		text := "package com.x.app." + strings.ReplaceAll(folder, "/", ".") + ";\n"
		for _, u := range uses {
			text += "import com.x.app." + u + ";\n"
		}
		return File{"src/com/x/app/" + folder + "/" + class + ".java", text + "class " + class + " {}"}
	}
	hexagonal := []File{}
	for _, f := range []string{"a", "b", "c"} {
		hexagonal = append(hexagonal, java(f+"/application/port/out", strings.ToUpper(f)+"Port"),
			java(f+"/application/usecase", strings.ToUpper(f)+"UseCase", f+".application.port.out."+strings.ToUpper(f)+"Port", f+".adapters.outbound."+strings.ToUpper(f)+"Repo"),
			java(f+"/adapters/outbound", strings.ToUpper(f)+"Repo", f+".application.port.out."+strings.ToUpper(f)+"Port"))
	}
	for name, c := range map[string]struct {
		files []File
		want  string
	}{
		"ports and adapters, by feature, with a shortcut": {hexagonal, "Hexagonal|port 3,store 3,usecase 3|store>port,usecase>port,usecase>store!|a,b,c"},
		"MVC of Laravel": {[]File{
			{"app/Http/Controllers/AController.php", "<?php\nuse App\\Models\\A;"}, {"app/Http/Controllers/BController.php", "<?php"},
			{"app/Models/A.php", "<?php"}, {"app/Models/B.php", "<?php"}, {"resources/views/a.blade.php", ""}, {"resources/views/b.blade.php", ""},
		}, "MVC|entry 2,view 2,model 2|entry>model|"},
		"layers, by the names of the files": {[]File{
			{"src/a.ts", ""}, {"src/AController.ts", `import { A } from "./AService"`}, {"src/BController.ts", ""}, {"src/AService.ts", `import { A } from "./ARepository"`}, {"src/BService.ts", ""}, {"src/ARepository.ts", ""}, {"src/BRepository.ts", ""},
		}, "Layers|entry 2,store 2,service 2|entry>service,service>store|"},
		"nothing known: no name": {[]File{{"main.go", ""}, {"tool.go", ""}}, "|||"},
		"too little to say it": {append([]File{{"controllers/a.js", ""}, {"controllers/b.js", ""}, {"models/a.js", ""}, {"models/b.js", ""}},
			many("x", 20)...), "|entry 2,model 2||"},
	} {
		if got := brief(Read(c.files)); got != c.want {
			t.Errorf("%s:\n got %s\nwant %s", name, got, c.want)
		}
	}
	if Read(nil) != nil {
		t.Error("without code there is no structure")
	}
}

func many(folder string, n int) (files []File) {
	for i := range n {
		files = append(files, File{fmt.Sprintf("%s/f%d.js", folder, i), ""})
	}
	return files
}
