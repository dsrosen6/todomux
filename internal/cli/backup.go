package cli

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/dsrosen6/todomux/internal/sqlite"
)

func newBackupCmd(env Environment) *cobra.Command {
	var force bool
	cmd := &cobra.Command{
		Use:   "backup [file]",
		Short: "Make a safe copy of the database",
		Long: `Make a copy of the database with your tasks, and print the copy's path. This
is safe while todomux or its server is running, and changes nothing in the
database.

With no file named, the copy goes beside the database, with the date and time
in its name. Only you can read the copy.

On a client, whose tasks are on a server, run it on the server.`,
		Example: `  todomux backup
  todomux backup ~/tasks.db`,
		Args: cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			file := ""
			if len(args) > 0 {
				if file = args[0]; file == "" { // such as from an unset variable
					return errors.New("the name of the file for the copy is empty")
				}
			}
			l, err := loadAndWarn(env, cmd)
			if err != nil {
				return err
			}
			path, err := (&Connections{l: l}).backup(cmd.Context(), file, force)
			if errors.Is(err, fs.ErrExist) {
				return fmt.Errorf("%s already exists: choose another file, or replace it with --force", file)
			}
			if err != nil {
				return err
			}
			_, err = fmt.Fprintln(cmd.OutOrStdout(), path)
			return err
		},
	}
	cmd.Flags().BoolVar(&force, "force", false, "replace the file if it exists; the database itself is never replaced")
	return cmd
}

// backup copies the local database to file, or to a dated file beside it if
// file is empty, and returns the copy's path. It fails when the tasks come
// from a server. If file exists the error wraps [fs.ErrExist], unless replace
// is set.
//
// [Connections.close] waits for it, so that quitting the app leaves a whole
// copy.
func (c *Connections) backup(ctx context.Context, file string, replace bool) (string, error) {
	c.changing.Lock()
	defer c.changing.Unlock()
	c.mu.Lock()
	closed := c.closed
	c.mu.Unlock()
	if closed { // too late for close to wait
		return "", context.Canceled
	}
	if server := c.Current().Server; server != "" {
		return "", fmt.Errorf("the tasks are on the server %s: run `todomux backup` there", oneLine(server))
	}
	c.l.mu.Lock()
	db := c.l.database().path
	c.l.mu.Unlock()
	if file != "" {
		file = absolute(file)
		return file, sqlite.Copy(ctx, db, file, replace)
	}
	db = absolute(db)
	name := filepath.Base(db)
	ext := filepath.Ext(name)
	if ext == name { // such as .todomux, which has none
		ext = ""
	}
	dated := filepath.Join(filepath.Dir(db), strings.TrimSuffix(name, ext)) + time.Now().Format("-2006-01-02-150405")
	file = dated + ext
	err := sqlite.Copy(ctx, db, file, false)
	for n := 2; errors.Is(err, fs.ErrExist); n++ { // two in one second
		file = fmt.Sprintf("%s-%d%s", dated, n, ext)
		err = sqlite.Copy(ctx, db, file, false)
	}
	return file, err
}
