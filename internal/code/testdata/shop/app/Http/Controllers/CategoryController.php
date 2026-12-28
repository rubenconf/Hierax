<?php
namespace App\Http\Controllers;
use App\Jobs\CreateCategory;
use App\Models\Category;
class CategoryController {
    public function store() { $this->dispatchSync(CreateCategory::from(request())); }
    public function destroy(Category $category) { $category->remove(); }
}
