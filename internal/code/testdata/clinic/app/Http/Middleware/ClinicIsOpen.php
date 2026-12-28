<?php
namespace App\Http\Middleware;
class ClinicIsOpen { public function handle($request, $next) { return $next($request); } }
