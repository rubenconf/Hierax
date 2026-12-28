<?php
namespace App\Models;
abstract class Base extends \Illuminate\Database\Eloquent\Model { public function remove() { return $this->delete(); } }
