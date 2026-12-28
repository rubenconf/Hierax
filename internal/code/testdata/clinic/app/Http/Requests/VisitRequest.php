<?php
namespace App\Http\Requests;
class VisitRequest extends \Illuminate\Foundation\Http\FormRequest {
    public function rules() { return ['reason' => 'required']; }
}
