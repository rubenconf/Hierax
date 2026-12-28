<?php
namespace App\Console\Commands;
use App\Models\Visit;
class Remind extends \Illuminate\Console\Command {
    protected $signature = 'visits:remind {--all}';
    public function handle() { foreach (Visit::whereNull('reminded')->get() as $visit) { $visit->save(); } }
}
