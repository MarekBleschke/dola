import { Navigate, Route, Routes } from "react-router";
import { Shell } from "./Shell";
import { Groceries, SavedGroceries } from "./groceries/Groceries";
import { Recipes, Recipe } from "./recipes/Recipes";
import { RecipeBook, RecipeBooks } from "./recipes/RecipeBooks";
import { PlanPage } from "./plans/PlanPage";
import { MealTypes } from "./plans/MealTypes";
import { FoodLibrary } from "./foods/FoodLibrary";
import { Intake } from "./intake/Intake";
import { Plans } from "./plans/Plans";
import { PrepGuide } from "./plans/PrepGuide";
import { HoldReloadWhileSaving } from "./useReloadHold";

export function App() {
  return (
    <>
      <HoldReloadWhileSaving />
      <Routes>
        <Route element={<Shell />}>
          <Route index element={<Navigate to="/intake" replace />} />
          <Route path="recipes/:id" element={<Recipe />} />
          <Route path="recipes/books" element={<RecipeBooks />} />
          <Route path="recipes/books/:id" element={<RecipeBook />} />
          <Route path="recipes" element={<Recipes />} />
          <Route path="meal-types" element={<MealTypes />} />
          <Route path="plans" element={<Plans />} />
          <Route path="plans/:id" element={<PlanPage />} />
          <Route path="plans/:id/guide" element={<PrepGuide />} />
          <Route path="guide" element={<PrepGuide />} />
          <Route path="groceries" element={<Groceries />} />
          <Route path="groceries/:id" element={<SavedGroceries />} />
          <Route path="food-library" element={<FoodLibrary />} />
          <Route path="intake" element={<Intake />} />
          <Route path="intake/:date" element={<Intake />} />
        </Route>
        <Route path="*" element={<Navigate to="/" replace />} />
      </Routes>
    </>
  );
}
