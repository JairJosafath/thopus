extends SceneTree
## Runs every test_* function of tests/*.gd. One returns "" when it passes.


func _init() -> void:
	var failed: int = 0
	var ran: int = 0
	for file: String in DirAccess.get_files_at("res://tests"):
		if not file.ends_with(".gd"):
			continue
		var suite: Object = (load("res://tests/" + file) as GDScript).new()
		for method: Dictionary in suite.get_method_list():
			var test_name: String = method["name"]
			if not test_name.begins_with("test_"):
				continue
			ran += 1
			var why: Variant = suite.call(test_name)
			if why is String and why == "":
				print("ok   ", test_name)
			else:
				failed += 1
				print("FAIL ", test_name, ": ", why)
	print("%d tests, %d failed" % [ran, failed])
	quit(1 if failed > 0 or ran == 0 else 0)
