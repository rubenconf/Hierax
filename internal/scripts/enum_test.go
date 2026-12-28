package scripts

import "testing"

func TestTheAddressOfAnEnum(t *testing.T) {
	r := Read([]File{
		{"src/enum.ts", "export enum Place {\n  Order = 'orders',\n  User = 'users',\n}"},
		{"src/a.ts", "import { Place } from './enum';\n@Controller(Place.Order)\nexport class A { @Get(':id') one() {} }\n@Controller(process.env.WHERE)\nexport class B { @Get() all() {} }"},
	})
	if r == nil || len(r.Routes) != 2 || r.Routes[0].Path != "/orders/:id" || r.Routes[1].Path != "/{WHERE}" {
		t.Errorf("%+v", r)
	}
}
