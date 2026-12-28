<?php
namespace App\Jobs;
class SaveMessage { public function handle() { \DB::insert('insert into messages (text) values (?)', ['x']); } }
