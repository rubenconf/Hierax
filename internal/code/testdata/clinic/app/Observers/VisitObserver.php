<?php
namespace App\Observers;
use App\Models\Visit;
class VisitObserver { public function created(Visit $visit) { \DB::table('audits')->insert(['id' => $visit->id]); } }
