package tree

import (
	"sync"

	sitter "github.com/odvcencio/gotreesitter"
	"github.com/odvcencio/gotreesitter/grammars/c_sharp"
	"github.com/odvcencio/gotreesitter/grammars/clojure"
	"github.com/odvcencio/gotreesitter/grammars/dart"
	"github.com/odvcencio/gotreesitter/grammars/elixir"
	"github.com/odvcencio/gotreesitter/grammars/erlang"
	"github.com/odvcencio/gotreesitter/grammars/fsharp"
	golang "github.com/odvcencio/gotreesitter/grammars/go"
	"github.com/odvcencio/gotreesitter/grammars/groovy"
	"github.com/odvcencio/gotreesitter/grammars/java"
	"github.com/odvcencio/gotreesitter/grammars/kotlin"
	"github.com/odvcencio/gotreesitter/grammars/lua"
	"github.com/odvcencio/gotreesitter/grammars/perl"
	"github.com/odvcencio/gotreesitter/grammars/ruby"
	"github.com/odvcencio/gotreesitter/grammars/rust"
	"github.com/odvcencio/gotreesitter/grammars/scala"
	"github.com/odvcencio/gotreesitter/grammars/swift"
)

var languages = map[string]func() *sitter.Language{
	".java": sync.OnceValue(java.Language), ".kt": sync.OnceValue(kotlin.Language), ".rs": sync.OnceValue(rust.Language), ".go": sync.OnceValue(golang.Language),
	".cs": sync.OnceValue(c_sharp.Language), ".swift": sync.OnceValue(swift.Language), ".dart": sync.OnceValue(dart.Language),
	".rb": sync.OnceValue(ruby.Language), ".scala": sync.OnceValue(scala.Language), ".groovy": sync.OnceValue(groovy.Language), ".lua": sync.OnceValue(lua.Language), ".erl": sync.OnceValue(erlang.Language), ".fs": sync.OnceValue(fsharp.Language),
	".ex": elixirs, ".exs": elixirs, ".clj": clojures, ".cljs": clojures, ".cljc": clojures, ".pl": perls, ".pm": perls,
}

var elixirs, clojures, perls = sync.OnceValue(elixir.Language), sync.OnceValue(clojure.Language), sync.OnceValue(perl.Language)

type walk struct{ *sitter.TreeCursor }

func Read(ext, text string) *Node {
	t, err := sitter.NewParser(languages[ext]()).Parse([]byte(text))
	if err != nil || t == nil || t.RootNode() == nil {
		return &Node{B: len(text)}
	}
	defer t.Release()
	return build(walk{sitter.NewTreeCursor(t.RootNode(), t)})
}

func (w walk) now() Node {
	n := w.CurrentNode()
	return Node{Kind: w.CurrentNodeType(), Field: w.CurrentFieldName(), Named: n.IsNamed(), A: int(n.StartByte()), B: int(n.EndByte())}
}

func (w walk) down() bool { return w.GotoFirstChild() }
func (w walk) next() bool { return w.GotoNextSibling() }
func (w walk) up() bool   { return w.GotoParent() }
