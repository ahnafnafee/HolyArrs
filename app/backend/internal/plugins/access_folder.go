package plugins

// FolderOf names the folder id was given that holds file (a real path, links
// followed) and the path inside it with forward slashes, as the plugin
// finds it under HOLYARRS_PLUGIN_FOLDER_<NAME>. ok is false when no folder
// of id holds it, or its approval does not cover what it asks for.
func (e *Engine) FolderOf(id, file string) (name, rel string, ok bool) {
	return e.folderOf(id, file, false)
}

// WritableFolderOf is FolderOf for a folder id may also write in.
func (e *Engine) WritableFolderOf(id, file string) (name, rel string, ok bool) {
	return e.folderOf(id, file, true)
}

// AnyTurnedOnWith says whether an installed, turned-on plugin was granted
// scope (covers decides what a grant includes). A plugin that is only
// restarting still counts.
func (e *Engine) AnyTurnedOnWith(scope string, covers func(held []string, need string) bool) bool {
	if e.init() != nil {
		return false
	}
	st, err := e.store.Load()
	if err != nil {
		return false
	}
	for id, p := range st.Plugins {
		if p.Enabled && covers(e.GrantedScopes(id), scope) {
			return true
		}
	}
	return false
}
