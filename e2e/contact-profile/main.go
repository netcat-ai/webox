package main

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"

	"github.com/netcat-ai/webox/internal/wechat"
	"github.com/netcat-ai/webox/internal/wechatapi"
	"github.com/netcat-ai/webox/internal/wechatdb"
)

type source struct {
	*wechat.State
	contacts *wechatdb.Store
}

func (s source) IsInitialized() bool { return true }
func (s source) ContactsByRoomID(id string) ([]wechatdb.Contact, error) {
	return s.contacts.ContactsByRoomID(id)
}
func (s source) ContactsByRemark(remark string) ([]wechatdb.Contact, error) {
	return s.contacts.ContactsByRemark(remark)
}
func must(err error) {
	if err != nil {
		panic(err)
	}
}
func main() {
	root, err := os.MkdirTemp("", "webox-contact-profile-")
	must(err)
	defer os.RemoveAll(root)
	must(os.MkdirAll(filepath.Join(root, "contact"), 0700))
	key := strings.Repeat("12", 32)
	q := url.Values{"_pragma_key": {"x'" + key + "'"}, "_pragma_cipher_page_size": {"4096"}}
	db, err := sql.Open("sqlite3", (&url.URL{Scheme: "file", Path: filepath.Join(root, "contact/contact.db"), RawQuery: q.Encode()}).String())
	must(err)
	_, err = db.Exec(`CREATE TABLE contact (username TEXT, remark TEXT, nick_name TEXT, alias TEXT, big_head_url TEXT, small_head_url TEXT, delete_flag INTEGER);
 INSERT INTO contact VALUES ('wxid_peer','webox.工作','小明','xiaoming','https://example.com/big.jpg','https://example.com/small.jpg',0),
 ('wxid_small','webox.备用','备用',NULL,NULL,'https://example.com/small.jpg',0),
 ('group@chatroom','webox.群聊','群聊',NULL,NULL,NULL,0),
 ('wxid_deleted','webox.工作','已删','deleted','https://example.com/deleted.jpg',NULL,1);`)
	must(err)
	must(db.Close())
	store, err := wechatdb.Open(root, map[string]string{"contact/contact.db": key})
	must(err)
	defer store.Close()
	server := httptest.NewServer(wechatapi.New("fixture", nil, source{contacts: store}, nil, slog.New(slog.NewTextHandler(io.Discard, nil))).Handler())
	defer server.Close()
	fetch := func(query string, auth bool) (int, []map[string]any) {
		req, err := http.NewRequest("GET", server.URL+"/ilink/bot/contacts?"+query, nil)
		must(err)
		if auth {
			req.Header.Set("Authorization", "Bearer fixture")
			req.Header.Set("AuthorizationType", "ilink_bot_token")
			req.Header.Set("X-WECHAT-UIN", "fixture")
		}
		res, err := http.DefaultClient.Do(req)
		must(err)
		defer res.Body.Close()
		var result struct{ Contacts []map[string]any }
		must(json.NewDecoder(res.Body).Decode(&result))
		return res.StatusCode, result.Contacts
	}
	status, contacts := fetch("roomid=wxid_peer", true)
	if status != 200 || len(contacts) != 1 || contacts[0]["nickname"] != "小明" || contacts[0]["wechat_id"] != "xiaoming" || contacts[0]["avatar_url"] != "https://example.com/big.jpg" {
		panic(fmt.Sprintf("profile missing: %d %v", status, contacts))
	}
	_, contacts = fetch("roomid=wxid_small", true)
	if contacts[0]["avatar_url"] != "https://example.com/small.jpg" {
		panic("small avatar fallback missing")
	}
	_, contacts = fetch("roomid=group%40chatroom", true)
	if len(contacts) != 1 || contacts[0]["avatar_url"] != nil {
		panic("null avatar handling")
	}
	_, contacts = fetch("remark=webox.%E5%B7%A5%E4%BD%9C", true)
	if len(contacts) != 1 || contacts[0]["roomid"] != "wxid_peer" {
		panic("deleted contact exposed")
	}
	status, _ = fetch("roomid=wxid_peer", false)
	if status != 401 {
		panic("authentication bypass")
	}
	fmt.Println(`{"passed":true,"checks":["encrypted contact database through authenticated HTTP","nickname and WeChat alias","large avatar and small fallback","null metadata","deleted contact excluded","unauthenticated denied"]}`)
}
