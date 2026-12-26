import { expect, type Locator } from "@playwright/test";
import { test } from "./own-server";
import { createPlan, firstMealTypeId, savePlan } from "./plans";

test("views share rows and provenance; custom drag persists on another device including hidden checked items", async ({ page, context, request, browser, baseURL }) => {
 const soup=await request.post("/api/recipes",{data:{name:"Soup",servings:1,ingredients:[{name:"Milk",amount:400,unit:"ml"},{name:"Bread",amount:1}]}});
 const pancakes=await request.post("/api/recipes",{data:{name:"Pancakes",servings:1,ingredients:[{name:"Milk",amount:600,unit:"ml"}]}});
 const soupID=(await soup.json() as {id:number}).id;
 const pancakeID=(await pancakes.json() as {id:number}).id;
 const mealTypeId=await firstMealTypeId(request);
 const one=await createPlan(request,"Week one");
 await savePlan(request,{...one,days:[{label:"Monday",meals:[{mealTypeId,recipeId:soupID,servings:1},{mealTypeId,recipeId:pancakeID,servings:1}]}]});
 const two=await createPlan(request,"Week two");
 await savePlan(request,{...two,days:[{label:"Tuesday",meals:[{mealTypeId,recipeId:soupID,servings:0.5}]}]});
 const created=await request.post("/api/grocery-lists",{data:{planId:one.id}});
 const list=(await created.json() as {id:number});
 expect((await request.post(`/api/grocery-lists/${list.id}/plan-items`,{data:{key:"week-two",items:[{name:"Milk",amount:200,unit:"ml",shares:[{recipeName:"Soup",planName:"Week two",amount:200}]},{name:"Bread",amount:0.5,shares:[{recipeName:"Soup",planName:"Week two",amount:0.5}]}]}})).ok()).toBeTruthy();
 expect((await request.post(`/api/grocery-lists/${list.id}/items`,{data:{text:"Soap"}})).ok()).toBeTruthy();
 await page.goto(`/groceries/${list.id}`);
 await expect(page.getByRole("tab",{name:"A–Z"})).toHaveAttribute("aria-selected","true");
 await expect(page.getByText("Pancakes (Week one), Soup (Week one, Week two)")).toBeVisible();
 await expect(page.getByRole("button",{name:/^Reorder /})).toHaveCount(0);
 await page.getByRole("tab",{name:"By recipe"}).click();
 await expect(page.getByRole("button",{name:/^Reorder /})).toHaveCount(0);
 await expect(page.getByRole("heading",{name:"Soup",exact:true})).toHaveCount(1);
 await expect(page.getByRole("heading",{name:"Added by hand",exact:true})).toBeVisible();
 await expect(page.getByText("600 ml of 1.2 L",{exact:true})).toHaveCount(2);
 await page.getByRole("button",{name:"Edit amount for milk"}).first().click();
 await expect(page.getByRole("textbox",{name:"Amount",exact:true})).toHaveCount(1);
 await page.getByRole("textbox",{name:"Amount",exact:true}).press("Escape");
 const milk=page.getByRole("checkbox",{name:"milk in the cart"});
 await milk.first().click();
 await expect(milk.nth(1)).toBeChecked();
 await page.getByRole("button",{name:"List actions"}).click();
 await page.getByRole("button",{name:"Move checked items to the cart (1)"}).click();
 await page.getByRole("tab",{name:"Custom"}).click();
 const handle=page.getByRole("button",{name:"Reorder bread"});
 await handle.focus();
 await page.keyboard.press("Space");
 await expect(page.getByText("Lifted bread.", { exact: true })).toBeAttached();
 const announcement=page.getByText("bread: place 1 of 2.", { exact: true });
 await expect(async()=>{
  await page.keyboard.press("ArrowUp");
  await expect(announcement).toBeAttached({timeout:200});
 }).toPass();
 await page.keyboard.press("Space");
 await expect.poll(async()=>{
  const current=await request.get(`/api/grocery-lists/${list.id}`);
  return (await current.json() as {items:{name:string}[]}).items.map(i=>i.name);
 }).toEqual(["bread","Soap","milk"]);
 await page.reload();
 await expect(page.getByRole("tab",{name:"Custom"})).toHaveAttribute("aria-selected","true");
 const second=await browser.newContext({baseURL});
 try{
  const other=await second.newPage();
  await other.goto(`/groceries/${list.id}`);
  await expect(other.getByRole("tab",{name:"A–Z"})).toHaveAttribute("aria-selected","true");
  await other.getByRole("tab",{name:"Custom"}).click();
  await expect(other.getByRole("checkbox",{name:"milk in the cart"})).toBeChecked();
  const labels=await other.getByRole("list",{name:"Grocery items"}).getByRole("checkbox").evaluateAll(nodes=>nodes.map(n=>n.getAttribute("aria-label")));
  expect(labels).toEqual(["bread in the cart","Soap in the cart","milk in the cart"]);
 }finally{await second.close();}
 await context.setOffline(true);
 await expect(page.getByRole("button",{name:"Reorder bread"})).toBeEnabled();
 await expect(page.getByText("Reordering needs the server.",{exact:true})).toHaveCount(0);
 await page.getByRole("tab",{name:"By recipe"}).click();
 await expect(page.getByRole("heading",{name:"Soup",exact:true})).toBeVisible();
 await page.getByRole("button",{name:"In the cart (1)"}).click();
 await page.getByRole("list",{name:"In the cart"}).getByRole("checkbox",{name:"milk in the cart"}).click();
 await expect(page.getByRole("button",{name:/In the cart/})).not.toBeVisible();
 await expect(page.getByRole("checkbox",{name:"milk in the cart"})).toHaveCount(2);
 await expect(page.getByRole("checkbox",{name:"milk in the cart"}).nth(1)).not.toBeChecked();
});

test("custom order rows drag after a hold while taps and swipes keep their meaning", async ({ page, request }) => {
 const created=await request.post("/api/grocery-lists",{data:{name:"Hold to drag"}});
 const list=(await created.json() as {id:number});
 expect((await request.post(`/api/grocery-lists/${list.id}/items`,{data:{text:"apples\nbread\ncheese"}})).ok()).toBeTruthy();
 const order=async()=>(await (await request.get(`/api/grocery-lists/${list.id}`)).json() as {items:{name:string}[]}).items.map(i=>i.name);
 const initial=await order();
 await page.goto(`/groceries/${list.id}`);
 await page.getByRole("tab",{name:"Custom"}).click();
 const rows=page.getByRole("list",{name:"Grocery items"}).getByRole("listitem");
 const last=initial[initial.length-1];
 const box=async(locator:Locator)=>{const found=await locator.boundingBox(); if(!found) throw new Error("row is not visible"); return found;};
 const lastBox=await box(page.getByRole("button",{name:last,exact:true}));
 const firstBox=await box(rows.first());
 await page.mouse.move(lastBox.x+lastBox.width/2,lastBox.y+lastBox.height/2);
 await page.mouse.down();
 // Held still, the row lifts once the hold is long enough.
 const lifted=page.locator("li[data-dragging]");
 await expect(lifted).toHaveCount(1);
 await page.mouse.move(lastBox.x+lastBox.width/2,lastBox.y+lastBox.height/2-2);
 await expect(lifted).toHaveCount(1);
 await expect(lifted).toHaveCSS("outline-width", "2px");
 await page.mouse.move(lastBox.x+lastBox.width/2,firstBox.y+5,{steps:15});
 await page.mouse.up();
 await expect.poll(order).toEqual([last,...initial.slice(0,-1)]);
 await expect(page.getByRole("textbox",{name:"Amount",exact:true})).toHaveCount(0);
 // dnd-kit swallows clicks for 50ms after a drop, so a release never counts as a tap;
 // the dropped row is already still, so tap again until that guard has passed.
 await expect(async()=>{
  await page.getByRole("button",{name:last,exact:true}).click();
  await expect(page.getByRole("textbox",{name:"Name",exact:true})).toBeVisible({timeout:200});
 }).toPass();
 await page.keyboard.press("Escape");
 const checkbox=page.getByRole("checkbox",{name:`${initial[0]} in the cart`});
 await checkbox.click();
 await expect(checkbox).toBeChecked();
 // A row ignores swipes while a check is saving, so let this one save first.
 const checkedOnServer=async()=>(await (await request.get(`/api/grocery-lists/${list.id}`)).json() as {items:{checked:boolean}[]}).items.filter(i=>i.checked).length;
 await expect.poll(checkedOnServer).toBe(1);
 const rowBox=await box(rows.nth(2));
 await page.mouse.move(rowBox.x+60,rowBox.y+rowBox.height/2);
 await page.mouse.down();
 await page.mouse.move(rowBox.x+rowBox.width*0.6,rowBox.y+rowBox.height/2+2,{steps:8});
 await page.mouse.up();
 await expect.poll(checkedOnServer).toBe(2);
 expect((await order()).slice(0,1)).toEqual([last]);
});

test("a finger lifts a custom order row immediately by its grip and after a hold on its body", async ({ page, request, context }) => {
 await page.addInitScript(()=>{
  const buzzes: unknown[]=[];
  Object.assign(window,{buzzes});
  navigator.vibrate=pattern=>{buzzes.push(pattern); return true;};
 });
 const buzzes=()=>page.evaluate(()=>(window as unknown as {buzzes:unknown[]}).buzzes.length);
 const list=await (await request.post("/api/grocery-lists",{data:{name:"Touch reordering"}})).json() as {id:number};
 expect((await request.post(`/api/grocery-lists/${list.id}/items`,{data:{text:"apples\nbread\ncheese"}})).ok()).toBeTruthy();
 const order=async()=>(await (await request.get(`/api/grocery-lists/${list.id}`)).json() as {items:{name:string}[]}).items.map(i=>i.name);
 await page.goto(`/groceries/${list.id}`);
 await page.getByRole("tab",{name:"Custom"}).click();
 const handle=page.getByRole("button",{name:"Reorder cheese",exact:true});
 const from=await handle.boundingBox();
 const to=await page.getByRole("button",{name:"Reorder apples",exact:true}).boundingBox();
 if(!from||!to) throw new Error("handles must be visible");
 const x=from.x+from.width/2, y=from.y+from.height/2;

 const session=await context.newCDPSession(page);
 const touch=(type:"touchStart"|"touchMove"|"touchEnd",...touchPoints:{x:number;y:number}[])=>session.send("Input.dispatchTouchEvent",{type,touchPoints});
 const lifted=page.locator("li[data-dragging]");
 await touch("touchStart",{x,y});
 expect(await buzzes()).toBe(1);
 await expect(lifted).toHaveCount(1);
 await touch("touchMove",{x,y:y-10});
 await touch("touchMove",{x,y:to.y+5});
 await touch("touchEnd");
 await expect.poll(order).toEqual(["cheese","apples","bread"]);
 const body=await page.getByRole("button",{name:"bread",exact:true}).boundingBox();
 if(!body) throw new Error("row body must be visible");
 const point={x:body.x+body.width/2,y:body.y+body.height/2};
 await touch("touchStart",point);
 expect(await buzzes()).toBe(1);
 await expect(lifted).toHaveCount(1);
 expect(await buzzes()).toBe(2);
 await touch("touchEnd");
 await expect(lifted).toHaveCount(0);
 await expect(page.getByRole("textbox",{name:"Name",exact:true})).toHaveCount(0);

});

test("saved device view and cart moves still apply when a list opens", async ({ page, request }) => {
 const created=await request.post("/api/grocery-lists",{data:{name:"Saved shopping"}});
 const list=await created.json() as {id:number};
 const added=await request.post(`/api/grocery-lists/${list.id}/items`,{data:{text:"apples\nbread"}});
 const groceries=await added.json() as {items:{id:number;name:string}[]};
 const apple=groceries.items.find(item=>item.name==="apples");
 if(!apple) throw new Error("apples were not added");
 expect((await request.put(`/api/grocery-lists/${list.id}/checks`,{data:{checks:[{id:apple.id,checked:true}]}})).ok()).toBeTruthy();
 await page.addInitScript(({id,itemId})=>{
  localStorage.setItem("grocery-view-mode","recipe");
  localStorage.setItem("grocery-cart-moves",JSON.stringify({[id]:[itemId]}));
 },{id:list.id,itemId:apple.id});
 await page.goto(`/groceries/${list.id}`);
 await expect(page.getByRole("tab",{name:"By recipe"})).toHaveAttribute("aria-selected","true");
 await expect(page.getByRole("list",{name:"Added by hand grocery items"}).getByRole("checkbox")).toHaveAttribute("aria-label","bread in the cart");
 await page.getByRole("button",{name:"In the cart (1)"}).click();
 await expect(page.getByRole("list",{name:"In the cart"}).getByRole("checkbox",{name:"apples in the cart"})).toBeChecked();
});
