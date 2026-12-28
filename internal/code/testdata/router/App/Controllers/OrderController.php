<?php
namespace App\Controllers;
use App\Models\Stock;
class OrderController
{
    public function __construct() { $this->db = new \PDO(getenv("DSN")); $this->stock = new Stock(); }
    public function all() { return $this->db->query("SELECT id FROM orders"); }
    public function create() { $this->db->exec("INSERT INTO orders (id) VALUES (1)"); }
    public function remove()
    {
        if (empty($_SESSION["user"])) {
            http_response_code(401);
            exit;
        }
        $this->db->exec("DELETE FROM orders");
    }
    public function enter()
    {
        if ($this->checkLogin()) {
            exit;
        }
    }
    private function checkLogin() { return isset($_SESSION["user"]); }
    public function mine() { $this->stock->left(); return $_SESSION["orders"]; }
}
