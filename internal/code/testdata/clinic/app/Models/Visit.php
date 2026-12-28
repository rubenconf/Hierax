<?php
namespace App\Models;
class Visit extends \Illuminate\Database\Eloquent\Model { public function doctor() { return $this->belongsTo(Doctor::class); } }
