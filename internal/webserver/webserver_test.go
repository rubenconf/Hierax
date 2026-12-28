package webserver

import (
	"strings"
	"testing"
	"testing/fstest"
)

func read(files map[string]string) *Set {
	root := fstest.MapFS{}
	for name, text := range files {
		root[name] = &fstest.MapFile{Data: []byte(text)}
	}
	return Read(root)
}

func before(t *testing.T, s *Set, want map[string]string) {
	t.Helper()
	for address, expected := range want {
		got := ""
		if _, r := s.Before(address); r != nil {
			got = r.Does + " " + r.What
		}
		if got != expected {
			t.Errorf("%s: %q, not %q", address, got, expected)
		}
	}
}

func TestNginx(t *testing.T) {
	s := read(map[string]string{"docker/nginx.conf": `
http {
  server {
    listen 80;
    root /srv/public; # the files
    location / { proxy_pass http://app:3000; }
    location /admin { auth_basic "Only us"; auth_basic_user_file /etc/pass; proxy_pass http://app:3000; }
    location = /admin/health { proxy_pass http://app:3000; }
    location ^~ /internal/ { deny all; }
    location /office { allow 10.0.0.0/8; deny all; proxy_pass http://app:3000; }
    location ~* "\.(bak|sql)$" { return 404; }
    location ~ ^/old { return 301 /new; }
  }
}`})
	before(t, s, map[string]string{
		"/": "", "/orders": "", "/admin/users": "asks a password", "/admin/health": "", "/internal/x.sql": "closes to everyone",
		"/office": "asks to come from some addresses", "/copy.SQL": "closes answers 404", "/old": "",
	})
	if x := s.Text(); !strings.Contains(x, "sends /: http://app:3000 (docker/nginx.conf:6)") || strings.Contains(x, "10.0.0.0") {
		t.Errorf("text:\n%s", x)
	}
}

func TestPasswordOfTheWholeServer(t *testing.T) {
	s := read(map[string]string{"nginx.conf": `server {
  auth_basic "x";
  location / { proxy_pass http://app; }
  location /hook { auth_basic off; proxy_pass http://app; }
}`})
	before(t, s, map[string]string{"/orders": "asks a password", "/hook": ""})
}

func TestApache(t *testing.T) {
	s := read(map[string]string{
		".htaccess": "RewriteEngine On\nRewriteRule ^(app|vendor)/ - [F,L]\nRewriteCond %{HTTPS} off\nRewriteRule ^maybe/ - [F]\n" +
			"<FilesMatch \"\\.(sql|lock)$\">\n<IfModule mod_authz_core.c>\nRequire all denied\n</IfModule>\n</FilesMatch>\nRewriteRule ^(.*)$ index.php [L]\n",
		"private/.htaccess": "Deny from all\n",
	})
	for name, closed := range map[string]bool{
		"app/Router.php": true, "index.php": false, "maybe/x.php": false, "deep/copy.sql": true, "private/a.php": true, "privates/a.php": false,
	} {
		if (s.File(name) != nil) != closed {
			t.Errorf("%s: closed = %v", name, !closed)
		}
	}
	s = read(map[string]string{"apache/site.conf": "<VirtualHost *:80>\nDocumentRoot /srv\nProxyPass /api http://app:3000\n<Location /admin>\nAuthType Basic\nRequire valid-user\n</Location>\n</VirtualHost>\n"})
	before(t, s, map[string]string{"/admin/x": "asks a password", "/administrators": "", "/api": ""})
}

func TestCaddy(t *testing.T) {
	s := read(map[string]string{"Caddyfile": "shop.example.com {\n  @private path /private/* /backup/*\n  respond @private 403\n  handle /admin/* {\n    basic_auth {\n      someone hash\n    }\n    reverse_proxy app:3000\n  }\n  reverse_proxy app:3000\n}\n"})
	before(t, s, map[string]string{"/private/x": "closes answers 403", "/backup/x": "closes answers 403", "/admin/x": "asks a password", "/orders": ""})
}

func TestIIS(t *testing.T) {
	s := read(map[string]string{"web.config": `<configuration><location path="admin"><system.web><authorization><deny users="?"/></authorization></system.web></location>
<system.webServer><security><requestFiltering><hiddenSegments><add segment="data"/></hiddenSegments></requestFiltering></security>
<rewrite><rules><rule name="a"><match url="^logs/"/><action type="CustomResponse" statusCode="403"/></rule></rules></rewrite></system.webServer></configuration>`})
	before(t, s, map[string]string{"/admin": "asks an account", "/data/x": "closes to everyone", "/logs/x": "closes to everyone", "/orders": ""})
}

func TestWhatCannotBeSaidIsNotApplied(t *testing.T) {
	closes := "server { location /admin { deny all; } }"
	before(t, read(map[string]string{"nginx.conf.example": closes}), map[string]string{"/admin": ""})
	before(t, read(map[string]string{"a/nginx.conf": closes, "b/nginx.conf": closes}), map[string]string{"/admin": ""})
	s := read(map[string]string{"haproxy.cfg": "frontend x"})
	if !strings.Contains(s.Text(), "haproxy.cfg: Hierax does not read") {
		t.Errorf("it does not say what it has not read: %q", s.Text())
	}
}
