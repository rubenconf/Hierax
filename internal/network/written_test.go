package network

import "testing"

func TestPortsWritten(t *testing.T) {
	got := PortsWritten([]File{
		{Path: "a.h", Text: "static const int kDefaultPort = 24800;\nint size = 4096;\n// port 7777\nexport(5555);\nreport(5556);"},
		{Path: "b.go", Text: "Address string `default:\"127.0.0.1:8384\"`"},
		{Path: "c.cpp", Text: "return value(u\"WebUI/Port\", 8080);\nconfig(\n  \"port\",\n  9091,\n);"},
	})
	ports := ""
	for _, w := range got {
		ports += w.Port + " " + w.Site + " "
	}
	if ports != "24800 a.h:1 8384 b.go:1 8080 c.cpp:1 9091 c.cpp:4 " {
		t.Error(ports)
	}
}

func TestATemplateOpensNoPort(t *testing.T) {
	if got := Read([]File{{Path: "a.component.html", Text: `<list [reset]="reset.bind(this)"></list>`}}, ""); len(got) > 0 {
		t.Error(got)
	}
}

func TestAnOffsetIsNoPort(t *testing.T) {
	got := Read([]File{{Path: "a.cpp", Text: "constexpr int CONTROL_PORT = 10;\nsock.bind(endpoint(addr, mapped(CONTROL_PORT)));"}}, "")
	if len(got) != 1 || got[0].Port != "" {
		t.Errorf("%+v", got)
	}
}
