package code

var modifier = map[string]bool{"public": true, "protected": true, "private": true, "static": true, "final": true, "abstract": true, "readonly": true}

func (f *source) attributes(i int) (r []call) {
	for j := i - 1; j >= 0; j-- {
		if f.is(j, "]") && f.is(f.par[j], "#[") {
			for k := f.par[j] + 1; k < j; k++ {
				if f.k(k) != 'i' {
					continue
				}
				c := call{n: f.ts[k].t, i: k}
				if f.is(k+1, "(") {
					c.args = f.parts(k + 1)
					k = f.par[k+1]
				}
				r = append(r, c)
			}
			j = f.par[j]
		} else if f.k(j) != 'i' || !modifier[f.ts[j].t] {
			break
		}
	}
	return r
}
