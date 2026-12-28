<?php
return Application::configure()->withMiddleware(function ($m) {
    $m->alias(['open' => \App\Http\Middleware\ClinicIsOpen::class]);
});
