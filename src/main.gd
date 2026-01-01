extends Node2D

var game := Game.new(randi())


func _process(delta: float) -> void:
	if game.is_over() and Input.is_action_just_pressed("ui_accept"):
		game = Game.new(randi())
	game.step(delta, Input.get_axis("ui_left", "ui_right"))
	queue_redraw()


func _draw() -> void:
	var font: Font = ThemeDB.fallback_font
	draw_rect(Rect2(0, 0, 480, 720), Color("10131c"))
	draw_circle(game.star, 14.0, Color("ffd166"))
	draw_rect(Rect2(game.player_x - 48.0, Game.FLOOR, 96, 16), Color("ef476f"))
	var line: String = "Score %d   Lives %d" % [game.score, game.lives]
	draw_string(font, Vector2(20, 40), line, HORIZONTAL_ALIGNMENT_LEFT, -1, 26)
	if game.is_over():
		draw_string(font, Vector2(90, 350), "Press Enter to play again", HORIZONTAL_ALIGNMENT_LEFT, -1, 26)
