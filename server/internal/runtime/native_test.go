package runtime_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
	"uniworker/internal/channel"
	"uniworker/internal/db"
)

func TestBotBridgeConversation(t *testing.T) {
	if _, err := exec.LookPath("node"); err != nil {
		t.Skip("Node required for IM bridge")
	}
	_, store, engine := setupTestEnv(t)
	store.SetSecretKey(strings.Repeat("a", 32))
	ctx := t.Context()
	if err := store.BindSender(ctx, "im-feishu", "ou_member", "u-songjia"); err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	script := filepath.Join(dir, "fake.mjs")
	err := os.WriteFile(script, []byte(`
 import {createInterface} from 'node:readline'
 import {writeFileSync} from 'node:fs'
 let seq=0
 function emit(text){
 const key=String(++seq)
 console.log(JSON.stringify({key,msg:{externalUserId:'ou_member',externalMsgId:'event'+key,chatType:'p2p',chatId:'chat',text}}))
 }
 createInterface({input:process.stdin}).on('line',s=>{
 const v=JSON.parse(s)
 if(v.accepted)return
 if(!seq){
 if(!v.secret||v.tenant!=='example-feishu')process.exit(1)
 console.log(JSON.stringify({status:'connected'}))
 emit('请问司龄满3年年假怎么结转？')
 return
 }
 const id=v.text?.match(/\/reply (\S+)/)?.[1]
 if(seq===1&&id){emit('/reply '+id+' 继续');return}
 writeFileSync(new URL('./result',import.meta.url),id||('failed:'+seq+v.text))
 })
 `), 0600)
	if err != nil {
		t.Fatal(err)
	}
	router := channel.NewRouter(store, engine)
	router.Start(ctx, script)
	defer router.StopBot("im-feishu")
	if err := router.Configure(ctx, "im-feishu", "native", "other", "credential"); err == nil {
		t.Fatal("changed tenant")
	}
	if err := router.Configure(ctx, "im-feishu", "native", "example-feishu", "credential"); err != nil {
		t.Fatal(err)
	}
	for range 100 {
		if b, err := os.ReadFile(filepath.Join(dir, "result")); err == nil {
			rows, err := store.ListIMInbox(ctx, 2)
			if err != nil || len(rows) != 2 || rows[0].TaskID != string(b) || rows[1].TaskID != string(b) {
				t.Fatal("conversation continuity failed", err, string(b))
			}
			if err := router.Configure(ctx, "im-feishu", "off", "", ""); err != nil || store.BotActive(ctx, "im-feishu") {
				t.Fatal("stop failed", err)
			}
			if _, _, err := store.Sender(ctx, "im-feishu", "feishu", "ou_member"); err == nil {
				t.Fatal("disabled bot accepted sender")
			}
			if err := store.BindSender(ctx, "im-feishu", "ou_second", "u-songjia"); err != nil {
				t.Fatal(err)
			}
			if _, _, err := store.Sender(ctx, "im-feishu", "feishu", "ou_second"); err == nil {
				t.Fatal("mapping restarted disabled bot")
			}
			mappings, err := store.Senders(ctx, "im-feishu", false)
			if err != nil {
				t.Fatal(err)
			}
			for _, m := range mappings {
				if m.External != "ou_second" {
					continue
				}
				if store.SetSenderArchived(ctx, "wrong", m.ID, true) || !store.SetSenderArchived(ctx, "im-feishu", m.ID, true) || store.SetSenderArchived(ctx, "im-feishu", m.ID, true) {
					t.Fatal("mapping scope or stale archive")
				}
				if active, err := store.Senders(ctx, "im-feishu", false); err != nil || hasSender(active, "ou_second") {
					t.Fatal("archived mapping still active", active, err)
				}
				if gone, err := store.Senders(ctx, "im-feishu", true); err != nil || len(gone) != 1 || gone[0].External != "ou_second" {
					t.Fatal("archived mapping not listed", gone, err)
				}
				if !store.SetSenderArchived(ctx, "im-feishu", m.ID, false) {
					t.Fatal("restore failed")
				}
				if active, err := store.Senders(ctx, "im-feishu", false); err != nil || !hasSender(active, "ou_second") {
					t.Fatal("restored mapping not active", active, err)
				}
				return
			}
			t.Fatal("missing mapping")
		}
		time.Sleep(100 * time.Millisecond)
	}
	t.Fatal("bridge timed out")
}

func hasSender(list []db.SenderMapping, external string) bool {
	for _, m := range list {
		if m.External == external {
			return true
		}
	}
	return false
}
