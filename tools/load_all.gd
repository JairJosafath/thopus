extends SceneTree
## Loads every script, scene and resource of the game, whether another one uses
## it or not: importing and exporting skip a script that doesn't compile when
## no scene names it.

const KINDS: PackedStringArray = ["gd", "gdshader", "tscn", "scn", "tres", "res"]


func _init() -> void:
	var loaded: int = 0
	var failed: int = 0
	for path: String in _files("res://"):
		var resource: Resource = load(path)
		var script: Script = resource as Script
		if resource == null or (script != null and not script.can_instantiate() and not script.is_abstract()):
			failed += 1
			print("FAIL ", path, " doesn't load")
		else:
			loaded += 1
	print("%d files load, %d don't" % [loaded, failed])
	quit(1 if failed > 0 or loaded == 0 else 0)


## The files of these kinds under a folder. Folders that start with a dot and
## ones that hold a .gdignore are not the game's, as for Godot itself.
func _files(folder: String) -> PackedStringArray:
	var found: PackedStringArray = []
	if FileAccess.file_exists(folder.path_join(".gdignore")):
		return found
	for name: String in DirAccess.get_files_at(folder):
		if name.get_extension() in KINDS:
			found.append(folder.path_join(name))
	for name: String in DirAccess.get_directories_at(folder):
		if not name.begins_with("."):
			found.append_array(_files(folder.path_join(name)))
	return found
