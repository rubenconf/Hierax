<?php
namespace App\Http\Controllers;
use App\Contracts\Agenda;
use App\Http\Requests\VisitRequest;
use App\Models\Visit;
class VisitController {
    private $agenda;
    public function __construct(Agenda $agenda) { $this->agenda = $agenda; }
    public function index() { return view('visits.index', ['visits' => Visit::with('doctor')->latest()->get()]); }
    public function store(VisitRequest $request) {
        $visit = $this->agenda->book($request->validated());
        if ($visit->urgent) {
            $visit->doctor->update(['busy' => true]);
        }
        return $visit;
    }
}
