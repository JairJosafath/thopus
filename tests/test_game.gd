extends RefCounted


func test_catching_a_star_scores() -> String:
	var g := Game.new()
	while g.score == 0 and g.lives == 3:
		g.step(0.02, 0.0)
	return "" if g.score == 1 and g.lives == 3 else "score %d lives %d" % [g.score, g.lives]


func test_missing_a_star_costs_a_life() -> String:
	var g := Game.new()
	while g.score == 0 and g.lives == 3:
		g.step(0.02, -1.0)
	return "" if g.lives == 2 and g.score == 0 else "score %d lives %d" % [g.score, g.lives]


func test_the_game_ends_and_stays_ended() -> String:
	var g := Game.new()
	g.lives = 0
	g.step(1.0, 1.0)
	return "" if g.is_over() and g.player_x == Game.WIDTH / 2.0 else "still moves"
