import { useState } from 'react';

const recipes = [
  { name: 'Pancakes', minutes: 20 },
  { name: 'Tomato soup', minutes: 35 },
  { name: 'Fried rice', minutes: 15 },
];

export default function App() {
  const [query, setQuery] = useState('');
  const shown = recipes.filter((recipe) => recipe.name.toLowerCase().includes(query.toLowerCase()));
  return (
    <main className="app">
      <h1>Recipe box</h1>
      <input className="search" value={query} onChange={(event) => setQuery(event.target.value)} placeholder="Search" />
      <ul className="recipes">
        {shown.map((recipe) => (
          <li key={recipe.name}>
            {recipe.name} <small>{recipe.minutes} min</small>
          </li>
        ))}
      </ul>
    </main>
  );
}
