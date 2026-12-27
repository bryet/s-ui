package app

import (
	"bytes"
	"encoding/json"
	"fmt"
	"mime/multipart"
	"net"
	"net/http"
	"os"
	"strconv"
	"testing"
	"time"

	"github.com/alireza0/s-ui/database"
	"github.com/alireza0/s-ui/database/model"
)

// Exercise both HTTP servers, the import response and the same restart path
// as main. Maintenance mode keeps the proxy core offline.
func TestLoopbackPanelRestore(t *testing.T) {
	if _, err := os.Stat("../web/html/index.html"); os.IsNotExist(err) {
		t.Skip("build web/html before running the panel integration test")
	}
	t.Setenv("SUI_DB_FOLDER", t.TempDir())
	t.Setenv("SUI_DEBUG", "false")
	a := NewApp()
	if err := a.Init(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		a.Stop()
		pool, err := database.GetDB().DB()
		if err == nil {
			pool.Close()
		}
	})
	db := database.GetDB()
	probe, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := probe.Addr().(*net.TCPAddr).Port
	probe.Close()
	for k, v := range map[string]string{
		"webPort":     strconv.Itoa(port),
		"webListen":   "127.0.0.1",
		"webPath":     "/restored/",
		"subListen":   "127.0.0.1",
		"subPort":     "0",
		"maintenance": "true",
	} {
		res := db.Model(&model.Setting{}).Where("key = ?", k).Update("value", v)
		if res.Error != nil || res.RowsAffected != 1 {
			t.Fatalf("fixture %s: %v", k, res.Error)
		}
	}
	if err := db.Create(&model.Tokens{Token: t.Name(), UserId: 1}).Error; err != nil {
		t.Fatal(err)
	}
	data, err := database.GetDb("")
	if err != nil {
		t.Fatal(err)
	}
	if err := db.Model(&model.Setting{}).Where("key = ?", "webPath").Update("value", "/old/").Error; err != nil {
		t.Fatal(err)
	}
	if err := a.Start(); err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	form := multipart.NewWriter(&buf)
	part, err := form.CreateFormFile("db", "snapshot.db")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := part.Write(data); err != nil {
		t.Fatal(err)
	}
	if err := form.Close(); err != nil {
		t.Fatal(err)
	}
	base := fmt.Sprintf("http://127.0.0.1:%d", port)
	client := &http.Client{Timeout: 10 * time.Second, Transport: &http.Transport{}}
	defer client.CloseIdleConnections()
	req, err := http.NewRequest("POST", base+"/old/apiv2/importdb", &buf)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", form.FormDataContentType())
	req.Header.Set("Token", t.Name())
	restored := a.Restored()
	rebooted := make(chan error, 1)
	go func() {
		select {
		case <-restored:
			rebooted <- a.RestartApp()
		case <-time.After(10 * time.Second):
			rebooted <- fmt.Errorf("missing restart")
		}
	}()
	res, err := client.Do(req)
	restartErr := <-rebooted
	if err != nil || restartErr != nil {
		t.Fatalf("upload %v restart %v", err, restartErr)
	}
	defer res.Body.Close()
	var reply struct {
		Success bool
		Obj     struct {
			PanelMoved bool
			Panel      struct{ Path string }
		}
	}
	if err := json.NewDecoder(res.Body).Decode(&reply); err != nil || !reply.Success || !reply.Obj.PanelMoved || reply.Obj.Panel.Path != "/restored/" {
		t.Fatalf("response %d %+v %v", res.StatusCode, reply, err)
	}
	req, err = http.NewRequest("GET", base+"/restored/apiv2/settings", nil)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Token", t.Name())
	res, err = client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	reply.Success = false
	if err := json.NewDecoder(res.Body).Decode(&reply); err != nil || !reply.Success {
		t.Fatalf("restarted read %d %v", res.StatusCode, err)
	}
	if err := a.RestartApp(); err != nil {
		t.Fatal(err)
	}
}
