package teldrive

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	_ "github.com/rclone/rclone/backend/local"
	"github.com/rclone/rclone/backend/teldrive/api"
	"github.com/rclone/rclone/fs"
	"github.com/rclone/rclone/fs/fshttp"
	rsync "github.com/rclone/rclone/fs/sync"
	"github.com/rclone/rclone/lib/dircache"
	"github.com/rclone/rclone/lib/pacer"
	"github.com/rclone/rclone/lib/rest"
)

func TestSyncLeavesServerGeneratedFiles(t *testing.T) {
	modTime := time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)
	file := func(id, name string, generated bool) api.FileInfo {
		return api.FileInfo{Id: id, Name: name, Type: "file", Size: 2, ParentId: "root", ModTime: modTime, Generated: generated}
	}
	var mu sync.Mutex
	var deleted []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/api/files/delete":
			var req api.RemoveFileRequest
			assert.NoError(t, json.NewDecoder(r.Body).Decode(&req))
			mu.Lock()
			deleted = append(deleted, req.Files...)
			mu.Unlock()
		case r.Method == http.MethodGet && r.URL.Path == "/api/files":
			res := api.ReadMetadataResponse{Meta: api.Meta{TotalPages: 1, CurrentPage: 1}}
			if r.URL.Query().Get("parentId") == "root" {
				res.Files = []api.FileInfo{
					file("kept", "keep.txt", false),
					file("alias", "folder.png", true),
					file("stray", "stray.txt", false),
					{Id: "album", Name: "album", Type: "folder", ParentId: "root", ModTime: modTime,
						Thumbnail: &api.FolderThumbnail{Id: "img", Name: "sunset.png", Custom: true}},
				}
			}
			assert.NoError(t, json.NewEncoder(w).Encode(res))
		default:
			t.Errorf("unexpected request: %s %s", r.Method, r.URL.Path)
			http.Error(w, "unexpected request", http.StatusBadRequest)
		}
	}))
	defer srv.Close()

	ctx := context.Background()
	fdst := &Fs{
		name: "test", rootFolderID: "root", userId: 1,
		opt:   Options{ChunkSize: 100 * fs.Mebi, PageSize: 500},
		srv:   rest.NewClient(fshttp.NewClient(ctx)).SetRoot(srv.URL),
		pacer: fs.NewPacer(ctx, pacer.NewDefault()),
	}
	fdst.features = (&fs.Features{CanHaveEmptyDirectories: true, ReadDirMetadata: true}).Fill(ctx, fdst)
	fdst.dirCache = dircache.New("", "root", fdst)

	entries, err := fdst.List(ctx, "")
	require.NoError(t, err)
	var metadata fs.Metadata
	for _, entry := range entries {
		if entry.Remote() == "album" {
			metadata, err = fs.GetMetadata(ctx, entry)
			require.NoError(t, err)
		}
	}
	assert.Equal(t, "sunset.png", metadata["folder-thumbnail"])

	dir := t.TempDir()
	require.NoError(t, os.Mkdir(filepath.Join(dir, "album"), 0o700))
	local := filepath.Join(dir, "keep.txt")
	require.NoError(t, os.WriteFile(local, []byte("hi"), 0o600))
	require.NoError(t, os.Chtimes(local, modTime, modTime))
	fsrc, err := fs.NewFs(ctx, dir)
	require.NoError(t, err)

	require.NoError(t, rsync.Sync(ctx, fdst, fsrc, false))
	assert.Equal(t, []string{"stray"}, deleted, "only the file the user put there is deleted")
}
