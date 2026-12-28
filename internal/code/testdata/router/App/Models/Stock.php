<?php
namespace App\Models;
class Stock
{
    public function left() { return $this->pdo->query('SELECT n FROM `24_shelves` WHERE n > 0'); }
}
