type Customer
  Name string required min=2 max=40
  Email string required contains=@
  Age int min=18 max=130
