<?php
require_once __DIR__ . '/App/Core/Router.php';
$view = Router::run();
include __DIR__ . '/App/Views/base.php';
