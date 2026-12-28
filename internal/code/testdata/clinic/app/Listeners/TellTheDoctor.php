<?php
namespace App\Listeners;
use App\Events\VisitBooked;
use App\Mail\NewVisit;
use Illuminate\Contracts\Queue\ShouldQueue;
class TellTheDoctor implements ShouldQueue {
    public function handle(VisitBooked $event) { \Mail::to('x')->send(new NewVisit($event->visit)); }
}
