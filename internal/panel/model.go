package panel

import (
	"errors"
	"slices"

	"hierax/internal/saved"
)

const withoutModel = "none"

func (p *Panel) ReadByChat() { p.byChat = true }

func (p *Panel) inUse(ms []model) string {
	chosen := saved.Model(p.folder)
	if chosen == withoutModel {
		return ""
	}
	for _, fits := range []func(model) bool{func(m model) bool { return m.Name == chosen }, func(m model) bool { return m.Company == "" && !p.byChat }} {
		if i := slices.IndexFunc(ms, fits); i >= 0 {
			return ms[i].Name
		}
	}
	return ""
}

func (p *Panel) Use(name string) error {
	ms := names(p.allModels())
	if name != "" && !slices.ContainsFunc(ms, func(m model) bool { return m.Name == name }) {
		return errors.New("choose one of the models: " + joinNames(ms))
	}
	keep := name
	if name == "" {
		keep = withoutModel
	}
	if err := saved.SetModel(p.folder, keep); err != nil {
		return err
	}
	p.mu.Lock()
	p.status.Models, p.status.Model = ms, name
	p.status.Version++
	p.mu.Unlock()
	p.start(name)
	return nil
}

func (p *Panel) start(name string) {
	if name != "" {
		p.Interpret(name)
	}
}
