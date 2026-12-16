package hooks

import (
	"context"
	"encoding/json"
	"errors"
	"path"
	"strings"
	"time"
)

// Process is the hook a plugin answers on (files.process) to change a new
// file after import, for example to drop audio tracks. The plugin only
// writes a new file; HolyArrs checks it and swaps it in.
const Process = "process"

func init() { Scopes[Process] = "files.process" }

// ProcessPlace is a place for the plugin: the name of one of its folders and
// the path inside it, with forward slashes.
type ProcessPlace struct {
	Folder string `json:"folder"`
	Path   string `json:"path"`
}

// ProcessAudio is what to do with the audio tracks. The numbers count the
// audio tracks only, from 0 in file order (ffmpeg's 0:a:N).
type ProcessAudio struct {
	// Keep are the audio tracks the new file holds, in this order.
	Keep []int `json:"keep"`
	// Default is the one audio track to mark default; -1 leaves the marks.
	Default int `json:"default"`
	// Languages are every audio track's language in the original, as two
	// letters; "" when the file names none.
	Languages []string `json:"languages"`
}

// ProcessAsk is one file to change (op "process").
type ProcessAsk struct {
	FileID int64 `json:"file_id"`
	// File is the video. The plugin reads it and never changes it.
	File ProcessPlace `json:"file"`
	// Work is the folder to write the new file in, on the same disk as the
	// video. HolyArrs empties it afterwards.
	Work  ProcessPlace `json:"work"`
	Audio ProcessAudio `json:"audio"`
}

// ProcessDone is the plugin's answer: the name of the new file in the work
// folder.
type ProcessDone struct {
	Name string `json:"name"`
}

// ProcessWait is how long HolyArrs waits for a changed file. Copying the
// tracks of a large film to a new file takes minutes on a slow disk.
const ProcessWait = 6 * time.Hour

// ProcessFile asks plugin to make the changed file and waits up to six
// hours. The answer must be a plain file name in the work folder.
func ProcessFile(ctx context.Context, b *Broker, plugin string, ask ProcessAsk) (string, error) {
	raw, err := b.Call(ctx, plugin, Process, "process", ask, ProcessWait)
	if err != nil {
		return "", err
	}
	var d ProcessDone
	if err := json.Unmarshal(raw, &d); err != nil {
		return "", errors.New("the plugin's answer could not be read")
	}
	if !cleanField(d.Name, 255) || d.Name == "" || d.Name != path.Base(d.Name) || strings.ContainsAny(d.Name, `/\`) || d.Name == "." || d.Name == ".." {
		return "", errors.New("the plugin did not name a file in the work folder")
	}
	return d.Name, nil
}
