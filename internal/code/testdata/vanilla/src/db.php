<?php
$pdo = new PDO(getenv('DSN'));
function register($pdo) { $pdo->exec("UPDATE counters SET n = n + 1"); }
