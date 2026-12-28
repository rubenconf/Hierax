<?php
use App\Http\Middleware\KeyApi;
use Illuminate\Foundation\Application;
use Illuminate\Foundation\Configuration\Middleware;

return Application::configure(basePath: dirname(__DIR__))
    ->withRouting(
        web: __DIR__.'/../routes/web.php',
        api: __DIR__.'/../routes/api.php',
        // apiPrefix: 'commented',
        apiPrefix: 'api/v1',
    )
    ->withMiddleware(function (Middleware $middleware) {
        $middleware->alias(['check' => \App\Http\Middleware\Check::class]);
        $middleware->group('internal', [\App\Http\Middleware\AuthenticateAdmin::class]);
    })->create();
