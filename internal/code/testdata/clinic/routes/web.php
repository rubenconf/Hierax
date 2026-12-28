<?php
use App\Http\Controllers\VisitController;
use Illuminate\Support\Facades\Route;
use Illuminate\Support\Facades\Schedule;
Route::get('/visits', [VisitController::class, 'index']);
Route::post('/visits', [VisitController::class, 'store'])->middleware('open');
Schedule::command('visits:remind --all')->when(true)->dailyAt('08:00');
