extends SceneTree
## Runs every test_* function of tests/*.gd. One returns "" when it passes, and
## what is wrong when it doesn't. It may await, for a test that needs frames.


func _initialize() -> void:
	var failed: int = 0
	var ran: int = 0
	for file: String in DirAccess.get_files_at("res://tests"):
		if not file.ends_with(".gd"):
			continue
		var script: GDScript = load("res://tests/" + file) as GDScript
		if script == null or not script.can_instantiate():
			failed += 1
			print("FAIL ", file, " doesn't load")
			continue
		for method: Dictionary in script.get_script_method_list():
			var test_name: String = method["name"]
			if not test_name.begins_with("test_"):
				continue
			ran += 1
			# A new one for each test, so none sees what another left.
			var suite: Object = script.new()
			var why: Variant = await suite.call(test_name)
			if why is String and why == "":
				print("ok   ", test_name)
			else:
				failed += 1
				print("FAIL ", test_name, ": ", why)
			if suite is Node:
				(suite as Node).free()
	print("%d tests, %d failed" % [ran, failed])
	quit(1 if failed > 0 or ran == 0 else 0)
