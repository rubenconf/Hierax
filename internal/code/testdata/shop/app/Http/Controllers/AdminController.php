<?php
namespace App\Http\Controllers;
class AdminController {
    public function users() { return \DB::select("SELECT u.* FROM users u JOIN roles r ON r.id = u.role_id"); }
}
