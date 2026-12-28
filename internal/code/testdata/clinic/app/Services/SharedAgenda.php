<?php
namespace App\Services;
use App\Events\VisitBooked;
use App\Models\Visit;
use Illuminate\Support\Facades\Http;
class SharedAgenda implements \App\Contracts\Agenda {
    public function book(array $data): Visit {
        $visit = Visit::create($data);
        event(new VisitBooked($visit));
        Http::withToken('x')->post('https://calendar.example.org/visits', $data);
        return $visit;
    }
}
