<?php
namespace App\Events;
class VisitBooked { public function __construct(public \App\Models\Visit $visit) {} }
