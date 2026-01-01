class_name Game
extends RefCounted
## The rules, without any drawing: tests call step() directly.

const WIDTH := 480.0
const FLOOR := 660.0
const REACH := 56.0

var player_x: float = WIDTH / 2.0
var star := Vector2(WIDTH / 2.0, 0.0)
var score: int = 0
var lives: int = 3
var _rng := RandomNumberGenerator.new()


func _init(random_seed: int = 1) -> void:
	_rng.seed = random_seed


func is_over() -> bool:
	return lives <= 0


func step(delta: float, direction: float) -> void:
	if is_over():
		return
	player_x = clampf(player_x + direction * 420.0 * delta, 0.0, WIDTH)
	star.y += (220.0 + 12.0 * score) * delta
	if star.y < FLOOR:
		return
	if absf(star.x - player_x) <= REACH:
		score += 1
	else:
		lives -= 1
	star = Vector2(_rng.randf_range(40.0, WIDTH - 40.0), 0.0)
