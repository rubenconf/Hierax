<?php
namespace App\Providers;
class AppServiceProvider {
    public function register() { $this->app->bind(\App\Contracts\Agenda::class, \App\Services\SharedAgenda::class); }
    public function boot() { \App\Models\Visit::observe(\App\Observers\VisitObserver::class); }
}
