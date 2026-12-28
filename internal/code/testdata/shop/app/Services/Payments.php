<?php
namespace App\Services;
class Payments {
    public function charge($order) { $this->note($order); }
    private function note($order) { \Illuminate\Support\Facades\DB::table('payments')->insert(['x' => 1]); }
}
