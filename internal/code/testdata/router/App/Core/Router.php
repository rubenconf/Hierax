<?php
namespace Core;
use App\Controllers\OrderController;
class Router
{
    public static function run()
    {
        $uri = trim(parse_url($_SERVER["REQUEST_URI"], PHP_URL_PATH), "/");
        $method = $_SERVER["REQUEST_METHOD"];
        $pages = ["" => "home.php", "about" => "about.php"];
        if ($method == "GET" && $uri == "api/orders") {
            $c = new OrderController();
            echo json_encode($c->all());
        }
        if ($method === "POST" && "api/orders" === $uri) {
            $c = new OrderController();
            $c->create();
        }
        if ($method != "GET" && $uri != "ignored") {
            header("X-Other: 1");
        }
        if ($method == "DELETE") {
            if ($uri == "api/orders/last") {
                (new OrderController())->remove();
            }
        }
        if ($uri == "login") {
            $c = new OrderController();
            $c->enter();
        }
        switch ($uri) {
            case "help":
                echo "help";
                break;
            case "mine":
                $c = new OrderController();
                $c->mine();
                break;
        }
        if (array_key_exists($uri, $pages)) {
            return __DIR__ . "/../Views/" . $pages[$uri];
        }
        return __DIR__ . "/../Views/404.php";
    }
}
