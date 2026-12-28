package rules

import (
	"fmt"
	"strings"
	"testing"
	"testing/fstest"
)

func TestFirebase(t *testing.T) {
	root := fstest.MapFS{
		"firestore.rules": {Data: []byte(`rules_version = '2';
service cloud.firestore {
  match /databases/{database}/documents {
    function signedIn() { return request.auth != null; }
    function owns(id) { return request.auth.uid == id; }
    // match /old/{id} { allow read: if true; }
    match /products/{id} {
      allow read;
      allow write: if signedIn() && request.auth.token.admin == true;
    }
    match /users/{id} {
      allow read: if signedIn();
      allow write: if owns(id)
      match /notes/{note} { allow get: if true; allow create: if (request.auth != null) || false; }
    }
    match /trial/{x} { allow read, write: if request.time < timestamp.date(2999, 1, 1); }
    match /ended/{x} { allow read, write: if request.time < timestamp.date(2020, 1, 1); }
  }
}`)},
		"storage.rules": {Data: []byte(`service firebase.storage {
  match /b/{bucket}/o {
    match /{all=**} { allow read: if true; }
    match /photos/{id} { allow delete: if request.auth.uid != null; }
  }
}`)},
		"database.rules.json": {Data: []byte(`{
  "rules": { // open by mistake
    "chat": { ".read": true, ".write": "auth != null", ".indexOn": ["date"], "$room": { ".write": "auth.uid === $room" } },
    "mine": { "$uid": { ".read": "auth.uid === $uid" } }
  }
}`)},
	}
	var got strings.Builder
	for _, x := range Read(root) {
		fmt.Fprintf(&got, "%s (%s) anyone%v account%v %s\n", x.Name, x.Rows, x.Anyone, x.SignedIn, x.Site)
	}
	want := `Realtime Database/chat (rows) anyone[read] account[add change delete] database.rules.json:3
Realtime Database/mine (rows) anyone[] account[] database.rules.json:4
Storage (files) anyone[read] account[] storage.rules:3
Storage/photos (files) anyone[read] account[delete] storage.rules:3
ended (documents) anyone[] account[] firestore.rules:17
products (documents) anyone[read] account[] firestore.rules:8
trial (documents) anyone[read add change delete] account[] firestore.rules:16
users (documents) anyone[] account[read] firestore.rules:12
users/notes (documents) anyone[] account[add] firestore.rules:14
`
	if got.String() != want {
		t.Errorf("got:\n%s", got.String())
	}
	everything := Read(fstest.MapFS{"firestore.rules": {Data: []byte("service cloud.firestore { match /databases/{database}/documents { match /{document=**} { allow read, write: if true; } match /a/{id} { allow read: if false; } } }")}})
	if len(everything) != 2 || len(everything[1].Anyone) != 4 || everything[0].Name != "Firestore" {
		t.Errorf("open above: %+v", everything)
	}
}
