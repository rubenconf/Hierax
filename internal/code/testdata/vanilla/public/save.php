<?php
session_start();
if (!isset($_SESSION['user'])) { exit; }
require '../src/db.php';
$q = $pdo->prepare('INSERT INTO clients (name) VALUES (?)');
$q->execute([$_POST['name']]);
register($pdo);
