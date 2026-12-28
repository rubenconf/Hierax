<?php
namespace App\Models;
class Category extends Base { protected $table = 'cat_products'; public function delete() { return parent::delete(); } }
