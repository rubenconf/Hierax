<?php
namespace App\Http\Controllers;
use App\Jobs\SaveMessage;
class ContactController {
    public function __invoke() { SaveMessage::dispatch(request('text')); }
}
